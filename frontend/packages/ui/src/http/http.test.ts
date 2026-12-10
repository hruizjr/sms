import { describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  createRequester,
  NetworkError,
  queryString,
  retryAfter,
  type Transport,
} from './http';

type Call = { url: string; init: RequestInit };

function setup(answer: () => Response | Promise<Response>, token: string | undefined = 'csrf-1') {
  const calls: Call[] = [];
  const transport: Transport = (url, init) => {
    calls.push({ url, init });
    return Promise.resolve(answer());
  };
  const onUnauthenticated = vi.fn();
  const request = createRequester({
    transport,
    basePath: '/api/v1',
    csrfToken: () => token,
    onUnauthenticated,
  });
  return { request, calls, onUnauthenticated };
}

function problem(status: number, type: string, headers: Record<string, string> = {}): Response {
  return new Response(
    JSON.stringify({ type: `https://example.invalid/problems/${type}`, title: type, status }),
    { status, headers: { 'Content-Type': 'application/problem+json', ...headers } },
  );
}

describe('createRequester', () => {
  it('sends reads below the base path without a CSRF token', async () => {
    const { request, calls } = setup(() => Response.json({ ok: true }));
    await expect(request('GET', '/things')).resolves.toMatchObject({ data: { ok: true } });
    expect(calls[0]?.url).toBe('/api/v1/things');
    expect(calls[0]?.init.headers).toEqual({ Accept: 'application/json' });
  });

  it('sends the CSRF token and a JSON body with state-changing requests', async () => {
    const { request, calls } = setup(() => Response.json({}));
    await request('POST', '/things', { body: { a: 1 } });
    expect(calls[0]?.init.headers).toEqual({
      Accept: 'application/json',
      'Content-Type': 'application/json',
      'X-CSRF-Token': 'csrf-1',
    });
    expect(calls[0]?.init.body).toBe('{"a":1}');
  });

  it('sends no CSRF token and reports no ended session for anonymous requests', async () => {
    const { request, calls, onUnauthenticated } = setup(() => problem(401, 'invalid-credentials'));
    const error = await request('POST', '/session', { body: {}, anonymous: true }).catch(
      (e: unknown) => e,
    );
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).problemType).toBe('invalid-credentials');
    expect(calls[0]?.init.headers).not.toHaveProperty('X-CSRF-Token');
    expect(onUnauthenticated).not.toHaveBeenCalled();
  });

  it('sends the CSRF token with a credential check and treats its 401 invalid-credentials as an answer', async () => {
    const { request, calls, onUnauthenticated } = setup(() => problem(401, 'invalid-credentials'));
    await expect(
      request('POST', '/code', { body: {}, checksCredentials: true }),
    ).rejects.toBeInstanceOf(ApiError);
    expect(calls[0]?.init.headers).toHaveProperty('X-CSRF-Token', 'csrf-1');
    expect(onUnauthenticated).not.toHaveBeenCalled();
  });

  it('still reports an ended session during a credential check', async () => {
    const { request, onUnauthenticated } = setup(() => problem(401, 'unauthenticated'));
    await expect(
      request('POST', '/code', { body: {}, checksCredentials: true }),
    ).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthenticated).toHaveBeenCalledOnce();
  });

  it('reports a 401 of a signed-in request centrally', async () => {
    const { request, onUnauthenticated } = setup(() => problem(401, 'unauthenticated'));
    await expect(request('GET', '/things')).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthenticated).toHaveBeenCalledOnce();
  });

  it('reads Retry-After and keeps problem extension members', async () => {
    const { request } = setup(() => {
      const body = { type: 'x/too-many-attempts', title: 't', status: 429, reason: 'r' };
      return new Response(JSON.stringify(body), { status: 429, headers: { 'Retry-After': '30' } });
    });
    const error = (await request('POST', '/x').catch((e: unknown) => e)) as ApiError;
    expect(error.retryAfterSeconds).toBe(30);
    expect(error.problem?.reason).toBe('r');
  });

  it('ignores a body that is not problem details', async () => {
    const { request } = setup(() => new Response('<html>', { status: 502 }));
    const error = (await request('GET', '/x').catch((e: unknown) => e)) as ApiError;
    expect(error.status).toBe(502);
    expect(error.problem).toBeUndefined();
    expect(error.problemType).toBe('');
  });

  it('turns a failed connection into a NetworkError', async () => {
    const { request } = setup(() => {
      throw new TypeError('Failed to fetch');
    });
    await expect(request('GET', '/x')).rejects.toBeInstanceOf(NetworkError);
  });

  it('reads no body from 204 answers', async () => {
    const { request } = setup(() => new Response(null, { status: 204 }));
    await expect(request('DELETE', '/x')).resolves.toMatchObject({ data: undefined });
  });
});

describe('retryAfter', () => {
  it.each([
    ['30', 30],
    [' 5 ', 5],
    [null, undefined],
    ['soon', undefined],
    ['-1', undefined],
    ['Wed, 21 Oct 2015 07:28:00 GMT', undefined],
  ])('reads %j as %j', (value, expected) => {
    expect(retryAfter(value)).toBe(expected);
  });
});

describe('queryString', () => {
  it('keeps the defined values only', () => {
    expect(queryString({ limit: 25, cursor: undefined, action: 'a b' })).toBe(
      '?limit=25&action=a+b',
    );
    expect(queryString({ cursor: undefined })).toBe('');
  });
});
