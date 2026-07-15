package alert

func (s *Service) CloseIdleConnections() {
	if s == nil || s.sender == nil || s.sender.client == nil {
		return
	}
	s.sender.client.CloseIdleConnections()
}
