package logger

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"sync"

	"github.com/samber/lo"
	"github.com/sirupsen/logrus"
)

type StreamLogHook struct {
	ch            chan string
	handler       func(msg string)
	stopFunc      func()
	streamEnabled bool
	stdio         io.Writer
	lock          *sync.Mutex
	pkgs          map[string]bool // 只传输指定包的日志
}

func NewStreamLogHook(handler func(msg string), stopFunc func(), pkgs ...string) *StreamLogHook {
	pkgs = lo.FilterMap(pkgs, func(v string, _ int) (string, bool) { return v, len(v) > 0 })
	return &StreamLogHook{
		ch:            make(chan string, 4096),
		handler:       handler,
		streamEnabled: true,
		stdio:         bufio.NewWriter(os.Stdout),
		stopFunc:      stopFunc,
		lock:          &sync.Mutex{},
		pkgs:          lo.SliceToMap(pkgs, func(v string) (string, bool) { return v, true }),
	}
}

func (s *StreamLogHook) Fire(entry *logrus.Entry) error {
	s.lock.Lock()
	if !s.streamEnabled {
		s.lock.Unlock()
		return nil
	}
	// 有过滤时需要过滤
	if len(s.pkgs) > 0 {
		pkgName, ok := entry.Data["pkg"].(string)
		if !ok {
			s.lock.Unlock()
			return nil
		}
		if _, ok := s.pkgs[pkgName]; !ok {
			s.lock.Unlock()
			return nil
		}
	}

	str, _ := entry.String()
	select {
	case s.ch <- str:
	default:
	}
	s.lock.Unlock()
	return nil
}

func (s *StreamLogHook) Close() error {
	s.lock.Lock()
	defer s.lock.Unlock()

	if !s.streamEnabled {
		return nil
	}
	s.streamEnabled = false
	close(s.ch)
	if s.stopFunc != nil {
		s.stopFunc()
	}
	return nil
}

func (s *StreamLogHook) Send() {
	defer func() {
		if err := recover(); err != nil {
			fmt.Printf("\n--------------------\ncatch panic !!! \nhandle server message error: %v, stack: %s\n--------------------\n", err, debug.Stack())
		}
	}()
	for msg := range s.ch {
		s.handler(msg)
	}
}

func (s *StreamLogHook) Levels() []logrus.Level {
	return logrus.AllLevels
}
