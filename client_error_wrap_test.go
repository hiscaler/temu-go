package temu

import (
	"errors"
	"testing"
)

func TestErrorWrapInvalidSignPreservesCodeAndCause(t *testing.T) {
	err := errorWrap(InvalidSignError, "invalid sign")
	if err == nil || err.Error() != "7000015: 无效的签名" {
		t.Fatalf("unexpected error: %v", err)
	}
	if !errors.Is(err, ErrInvalidSign) {
		t.Fatalf("invalid sign cause was not preserved: %v", err)
	}
}

func TestErrorWrapNotFoundPreservesCodeAndCause(t *testing.T) {
	err := errorWrap(NotFoundError, "not found")
	if err == nil || err.Error() != "404: 数据不存在" {
		t.Fatalf("unexpected error: %v", err)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("not found cause was not preserved: %v", err)
	}
}
