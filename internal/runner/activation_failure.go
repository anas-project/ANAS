package runner

import (
	"errors"
	"fmt"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/compose"
	"strings"
)

// Persist the primary failure before any recovery command can fail or hang.
// The legacy failure text remains readable; structured detail never replaces it.
func activationFailure(base, id, code string, cause error, candidate *app, candidateRoot string, previous *app, previousRoot string, jsonMode bool) *CLIError {
	return recordActivationFailure(base, id, code, cause, func() []map[string]any {
		outcomes := []map[string]any{}
		var cleanupError error
		if candidate != nil {
			cleanupError = candidate.stopRelease(candidateRoot, jsonMode)
			outcomes = append(outcomes, recoveryResult("candidate_stop", cleanupError))
		}
		if previous != nil {
			if candidate != nil && len(candidate.postgresMaintenance) > 0 {
				outcomes = append(outcomes, recoveryResult("previous_restore", errors.New("not attempted: PostgreSQL shared data may have changed; services remain stopped, retry the frozen candidate or restore the ANAS recovery point")))
			} else {
				outcomes = append(outcomes, recoveryResult("previous_restore", restoreAfterConfirmedCleanup(cleanupError, func() error {
					return startDeployment(previous, previousRoot, previous.order, jsonMode)
				})))
			}
		}
		return outcomes
	})
}
func recoveryResult(phase string, err error) map[string]any {
	r := map[string]any{"phase": phase, "status": "succeeded"}
	if err != nil {
		r["status"] = "failed"
		r["message"] = err.Error()
	}
	return r
}
func recordActivationFailure(base, id, code string, cause error, recover func() []map[string]any) *CLIError {
	primary := map[string]any{"code": code, "message": cause.Error()}
	var failedModule *moduleActivationError
	if errors.As(cause, &failedModule) {
		primary["module"] = failedModule.module
	}
	var command *compose.CommandFailure
	if errors.As(cause, &command) {
		primary["command"] = command
	}
	detail := map[string]any{"primary": primary, "recovery": []map[string]any{}}
	state, readErr := loadDeploymentState(base, id)
	var persistErr error
	if readErr != nil {
		persistErr = readErr
	} else {
		state.Status = "failed"
		state.Failure = cause.Error()
		state.FailureDetail = detail
		persistErr = saveDeploymentState(base, state)
	}
	outcomes := recover()
	if persistErr != nil {
		outcomes = append(outcomes, recoveryResult("primary_persist", persistErr))
	}
	detail["recovery"] = outcomes
	if readErr == nil {
		if err := saveDeploymentState(base, state); err != nil {
			outcomes = append(outcomes, recoveryResult("recovery_persist", err))
			detail["recovery"] = outcomes
		}
	}
	addPublicActivationReason(detail, cause)
	parts := []string{cause.Error()}
	for _, r := range outcomes {
		parts = append(parts, fmt.Sprintf("recovery %s: %s", r["phase"], r["status"]))
	}
	return &CLIError{Code: code, Message: strings.Join(parts, "; "), Detail: detail, Exit: exitFailure}
}

// moduleActivationError names the Module whose activation failed so the
// console can say which one, without exposing the command output. Its text
// is the cause's, unchanged.
type moduleActivationError struct {
	module string
	err    error
}

func (e *moduleActivationError) Error() string { return e.err.Error() }
func (e *moduleActivationError) Unwrap() error { return e.err }

// publicActivationError carries a reason a console job may show. Only the
// credential barrier uses it: runCredentialHook discards Hook stderr and
// response values, so the text names Modules, phases and credential IDs.
// Compose and other Hook failures quote command output and must not use it.
type publicActivationError struct {
	error
	reason string
}

func (e *publicActivationError) Unwrap() error { return e.error }

func addPublicActivationReason(detail map[string]any, cause error) {
	var public *publicActivationError
	if errors.As(cause, &public) {
		detail[application.PublicReasonDetailKey] = public.reason
	}
}

func startFailure(cause error) *CLIError {
	failure := failuref("start_failed", "%s", cause.Error())
	detail := map[string]any{}
	addPublicActivationReason(detail, cause)
	if len(detail) > 0 {
		failure.Detail = detail
	}
	return failure
}
