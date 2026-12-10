import { act, fireEvent } from '@testing-library/react';

/*
 * Small input helpers over fireEvent (no user-event dependency): each sets a value or clicks inside
 * act(), so state updates and pending promises settle before the test continues.
 */

export async function type(element: HTMLElement, value: string): Promise<void> {
  const current = (element as HTMLInputElement).value;
  await act(async () => {
    fireEvent.change(element, { target: { value: current + value } });
    await Promise.resolve();
  });
}

export async function click(element: HTMLElement): Promise<void> {
  await act(async () => {
    fireEvent.click(element);
    await Promise.resolve();
  });
}
