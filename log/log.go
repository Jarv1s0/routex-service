package log

import (
	"fmt"
	"io"
	stdlog "log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const defaultMaxLogFileBytes int64 = 10 * 1024 * 1024

var (
	logger   = newLogger(zapcore.AddSync(os.Stderr))
	loggerMu sync.RWMutex
	sugar    = logger.Sugar()
)

type rotatingLogFile struct {
	mu           sync.Mutex
	file         *os.File
	currentPath  string
	previousPath string
	maxBytes     int64
	size         int64
	closed       bool
}

func newRotatingLogFile(currentPath, previousPath string, maxBytes int64) (*rotatingLogFile, error) {
	if err := rotateLogFiles(currentPath, previousPath); err != nil {
		return nil, err
	}

	file, err := os.OpenFile(currentPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}

	return &rotatingLogFile{
		file:         file,
		currentPath:  currentPath,
		previousPath: previousPath,
		maxBytes:     maxBytes,
	}, nil
}

func (w *rotatingLogFile) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed || w.file == nil {
		return 0, os.ErrClosed
	}

	if w.maxBytes > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}

	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingLogFile) Sync() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed || w.file == nil {
		return nil
	}
	return w.file.Sync()
}

func (w *rotatingLogFile) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}
	w.closed = true
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *rotatingLogFile) rotateLocked() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}

	if err := rotateLogFiles(w.currentPath, w.previousPath); err != nil {
		return err
	}

	file, err := os.OpenFile(w.currentPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}

	w.file = file
	w.size = 0
	return nil
}

func currentLogPath() string {
	return filepath.Join(os.TempDir(), "routex-service.log")
}

func previousLogPath() string {
	return filepath.Join(os.TempDir(), "routex-service.previous.log")
}

func rotateLogFiles(currentPath, previousPath string) error {
	if err := os.Remove(previousPath); err != nil && !os.IsNotExist(err) {
		return err
	}

	if err := os.Rename(currentPath, previousPath); err != nil && !os.IsNotExist(err) {
		return err
	}

	return nil
}

func InitLogging() (io.Closer, error) {
	rotatingFile, err := newRotatingLogFile(currentLogPath(), previousLogPath(), defaultMaxLogFileBytes)
	if err != nil {
		return nil, err
	}

	os.Stdout = rotatingFile.file
	os.Stderr = rotatingFile.file

	setLogger(newLogger(rotatingFile))
	redirectStdLog()
	return rotatingFile, nil
}

func newLogger(ws zapcore.WriteSyncer) *zap.Logger {
	encoderCfg := zap.NewProductionEncoderConfig()
	encoderCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	encoder := zapcore.NewJSONEncoder(encoderCfg)
	return zap.New(zapcore.NewCore(encoder, ws, zapcore.InfoLevel), zap.AddCaller(), zap.AddCallerSkip(1))
}

func setLogger(newLog *zap.Logger) {
	loggerMu.Lock()
	defer loggerMu.Unlock()
	logger = newLog
	sugar = newLog.Sugar()
}

func L() *zap.Logger {
	loggerMu.RLock()
	defer loggerMu.RUnlock()
	return logger
}

func S() *zap.SugaredLogger {
	loggerMu.RLock()
	defer loggerMu.RUnlock()
	return sugar
}

func Sync() {
	loggerMu.RLock()
	defer loggerMu.RUnlock()
	if logger != nil {
		_ = logger.Sync()
	}
}

func redirectStdLog() {
	stdLogger, err := zap.NewStdLogAt(L().WithOptions(zap.AddCallerSkip(1)), zap.InfoLevel)
	if err != nil {
		return
	}
	stdlog.SetOutput(stdLogger.Writer())
	stdlog.SetFlags(0)
}

func Fatal(v ...any) {
	S().Fatal(fmt.Sprint(v...))
}

func Print(v ...any) {
	S().Info(fmt.Sprint(v...))
}

func Printf(format string, v ...any) {
	S().Infof(format, v...)
}

func Println(v ...any) {
	S().Info(strings.TrimSuffix(fmt.Sprintln(v...), "\n"))
}
