package logger

import (
	"fmt"
	"log"
	"os"
)

type Logger struct {
	infoLog  *log.Logger
	errorLog *log.Logger
}

func NewLogger() *Logger {
	return &Logger{
		infoLog:  log.New(os.Stdout, "[INFO] ", log.LstdFlags|log.Lshortfile),
		errorLog: log.New(os.Stderr, "[ERROR] ", log.LstdFlags|log.Lshortfile),
	}
}

func (l *Logger) Info(msg string, args ...interface{}) {
	if len(args)%2 != 0 {
		l.infoLog.Printf("%s: invalid args count", msg)
		return
	}
	parts := []interface{}{msg}
	for i := 0; i < len(args); i += 2 {
		parts = append(parts, fmt.Sprintf("%v=%v", args[i], args[i+1]))
	}
	l.infoLog.Println(parts...)
}

func (l *Logger) Error(msg string, args ...interface{}) {
	if len(args)%2 != 0 {
		l.errorLog.Printf("%s: invalid args count", msg)
		return
	}
	parts := []interface{}{msg}
	for i := 0; i < len(args); i += 2 {
		parts = append(parts, fmt.Sprintf("%v=%v", args[i], args[i+1]))
	}
	l.errorLog.Println(parts...)
}

func (l *Logger) Fatal(msg string, args ...interface{}) {
	l.Error(msg, args...)
	os.Exit(1)
}

