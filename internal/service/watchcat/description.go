package watchcat

func (s *WatchCatServiceImpl) GetDescription() string {
	return "Checks device health and restarts the driver after a connection loss (serial or TCP)."
}
