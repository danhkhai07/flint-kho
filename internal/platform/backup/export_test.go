package backup

// StopAt lets a test cut the power at one stage of a restore.
func (p *Plan) StopAt(stage string, err error) {
	p.stop = func(now string) error {
		if now == stage {
			return err
		}
		return nil
	}
}
