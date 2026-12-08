package signalcenter

import "testing"

func TestRegistry_HostDiskLowBelongsToTheHostModule(t *testing.T) {
	t.Parallel()
	owner, registered := IsRegistered(CodeHostDiskLow)
	if !registered || owner != ModuleHost || !CodeHostDiskLow.BelongsTo(ModuleHost) {
		t.Fatalf("owner = %q, registered = %v, want %s registered by %s", owner, registered, CodeHostDiskLow, ModuleHost)
	}
	normalized, drift := Normalize(Event{Module: ModuleHost, Origin: "Test.emit", Kind: KindLoopWarning, Severity: SeverityWarn, Code: CodeHostDiskLow, Reason: "disk low"})
	if drift != nil || normalized.Code != CodeHostDiskLow {
		t.Errorf("a registered WARN code must normalize without drift: %v %+v", drift, normalized)
	}
}

func TestRegistry_HostVerifyLockLongWaitAndHeldBelongToTheHostModule(t *testing.T) {
	t.Parallel()
	for _, code := range []Code{CodeHostVerifyLockLongWait, CodeHostVerifyLockHeld} {
		owner, registered := IsRegistered(code)
		if !registered || owner != ModuleHost || !code.BelongsTo(ModuleHost) {
			t.Errorf("owner = %q, registered = %v, want %s registered by %s", owner, registered, code, ModuleHost)
		}
	}
	if CodeHostVerifyLockLongWait != "HOST_VERIFY_LOCK_LONG_WAIT" || CodeHostVerifyLockHeld != "HOST_VERIFY_LOCK_HELD" {
		t.Errorf("the code strings changed: %s, %s", CodeHostVerifyLockLongWait, CodeHostVerifyLockHeld)
	}
}

func TestRegistry_HostVerifyLockWaitBelongsToTheHostModule(t *testing.T) {
	t.Parallel()
	for _, code := range []Code{CodeHostVerifyLockWait, CodeHostTierLockWait} {
		owner, registered := IsRegistered(code)
		if !registered || owner != ModuleHost || !code.BelongsTo(ModuleHost) {
			t.Fatalf("owner = %q, registered = %v, want %s registered by %s", owner, registered, code, ModuleHost)
		}
	}
}

func TestRegistry_HostGoCacheTrimmedBelongsToTheHostModule(t *testing.T) {
	t.Parallel()
	owner, registered := IsRegistered(CodeHostGoCacheTrimmed)
	if !registered || owner != ModuleHost || !CodeHostGoCacheTrimmed.BelongsTo(ModuleHost) {
		t.Fatalf("owner = %q, registered = %v, want %s registered by %s", owner, registered, CodeHostGoCacheTrimmed, ModuleHost)
	}
}
