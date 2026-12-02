package dossier

type CloseoutFile struct {
	Path string
	Data []byte
}

type CloseoutPair struct {
	Subject string
	Files   []CloseoutFile
}

func LoadPending(projectRoot string, n int) (CloseoutPair, error) {
	jsonB, mdB, err := loadPendingPair(projectRoot, n)
	if err != nil {
		return CloseoutPair{}, err
	}
	paths, subject := CorpusPair(n)
	return CloseoutPair{Subject: subject, Files: []CloseoutFile{{paths[0], jsonB}, {paths[1], mdB}}}, nil
}

func ClearPending(projectRoot string, n int) error {
	return removePending(PendingDir(projectRoot), n)
}
