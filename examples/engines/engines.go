// Package engines holds the examples of the engines page.
package engines

import "github.com/goceleris/celeris"

// docs:start choose

func epollServer() *celeris.Server {
	return celeris.New(celeris.Config{Engine: celeris.Epoll})
}

// docs:end choose

// docs:start running

func running(s *celeris.Server) string {
	info := s.EngineInfo()
	if info == nil {
		return "not started"
	}
	return info.Type.String()
}

// docs:end running

// The functions above, for the tests.
var (
	EpollServer = epollServer
	Running     = running
)
