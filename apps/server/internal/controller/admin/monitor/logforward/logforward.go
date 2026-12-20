package logforward

import (
	logforwardv1 "vogo/api/admin/monitor/logforward/v1"
	forward "vogo/internal/library/logforward"
)

func toSettingsDTO(s forward.Settings) logforwardv1.Settings {
	brokers := s.Brokers
	if brokers == nil {
		brokers = []string{}
	}
	return logforwardv1.Settings{Brokers: brokers, Topic: s.Topic, SASLMechanism: s.SASLMechanism, TLS: s.TLS, Username: s.Username,
		URL: s.URL, Index: s.Index, AuthMode: s.AuthMode, SourceType: s.SourceType, HeaderName: s.HeaderName}
}

func fromSettingsDTO(s logforwardv1.Settings) forward.Settings {
	return forward.Settings{Brokers: s.Brokers, Topic: s.Topic, SASLMechanism: s.SASLMechanism, TLS: s.TLS, Username: s.Username,
		URL: s.URL, Index: s.Index, AuthMode: s.AuthMode, SourceType: s.SourceType, HeaderName: s.HeaderName}
}
