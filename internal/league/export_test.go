package league

// SetCloseFault sets the fault CloseSeasonTx calls after writing results.
func SetCloseFault(f func() error) { closeFault = f }
