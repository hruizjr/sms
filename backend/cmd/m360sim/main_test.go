package main

import (
	"testing"
	"time"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestLoad(t *testing.T) {
	t.Parallel()
	base := map[string]string{"M360SIM_APP_KEY": "k", "M360SIM_APP_SECRET": "s", "M360SIM_SENDER_IDS": " A , B ,"}
	s, err := load(env(base))
	if err != nil {
		t.Fatal(err)
	}
	if s.listen != "127.0.0.1:8090" || len(s.cfg.SenderIDs) != 2 || s.cfg.ReportDelay != time.Second || s.cfg.ReportURL != "" {
		t.Errorf("settings %+v", s)
	}
	for name, change := range map[string]map[string]string{
		"production": {"APP_ENV": "production"},
		"no key":     {"M360SIM_APP_KEY": ""},
		"no senders": {"M360SIM_SENDER_IDS": " , "},
		"bad delay":  {"M360SIM_REPORT_DELAY": "soon"},
		"neg delay":  {"M360SIM_REPORT_DELAY": "-1s"},
		"no secret":  {"M360SIM_APP_SECRET": " "},
	} {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range change {
			m[k] = v
		}
		if _, err := load(env(m)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
