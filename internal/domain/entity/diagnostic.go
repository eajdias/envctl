package entity

// Diagnostic constructors centralize the audit/fixHint idiom in one place:
// every call site that used to spell the five-field literal now names the
// severity up front. fixHint is optional; an omitted hint is the struct zero
// value (""), so a migrated call site produces a byte-identical Diagnostic.
func OK(system, target, details string, fixHint ...string) Diagnostic {
	return newDiagnostic(DiagOK, system, target, details, fixHint)
}

// Info records context the operator did not ask to change: absence is
// signal, never drift, so Info never carries a warning.
func Info(system, target, details string, fixHint ...string) Diagnostic {
	return newDiagnostic(DiagInfo, system, target, details, fixHint)
}

// Warn asks the operator to look: the fourth argument is the remediation.
func Warn(system, target, details string, fixHint ...string) Diagnostic {
	return newDiagnostic(DiagWarning, system, target, details, fixHint)
}

// Error blocks the run: the fourth argument is the remediation.
func Error(system, target, details string, fixHint ...string) Diagnostic {
	return newDiagnostic(DiagError, system, target, details, fixHint)
}

func newDiagnostic(status DiagnosticStatus, system, target, details string, fixHint []string) Diagnostic {
	d := Diagnostic{Category: status, System: system, Target: target, Details: details}
	if len(fixHint) > 0 {
		d.FixHint = fixHint[0]
	}
	return d
}

// WithCode returns a copy carrying a stable diagnostic code. The legacy
// constructors keep optional fields at their zero value, so existing call
// sites produce byte-identical output until they opt in.
func (d Diagnostic) WithCode(code string) Diagnostic {
	d.Code = code
	return d
}

// WithDependsOn returns a copy whose display is suppressed when any of the
// given codes is present in the active diagnostic set.
func (d Diagnostic) WithDependsOn(codes ...string) Diagnostic {
	d.DependsOn = append([]string(nil), codes...)
	return d
}

// WithPrimaryAction returns a copy carrying the exact repair command.
func (d Diagnostic) WithPrimaryAction(cmd string) Diagnostic {
	d.PrimaryAction = cmd
	return d
}

// SuppressDependents drops diagnostics whose DependsOn codes are present in
// the same set, keeping the remaining items in their original order.
func SuppressDependents(diags []Diagnostic) []Diagnostic {
	if len(diags) == 0 {
		return diags
	}
	active := make(map[string]struct{}, len(diags))
	for _, d := range diags {
		if d.Code != "" {
			active[d.Code] = struct{}{}
		}
	}
	kept := make([]Diagnostic, 0, len(diags))
	for _, d := range diags {
		suppressed := false
		for _, dep := range d.DependsOn {
			if _, ok := active[dep]; ok {
				suppressed = true
				break
			}
		}
		if !suppressed {
			kept = append(kept, d)
		}
	}
	return kept
}
