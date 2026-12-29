// REQUIREMENTS: CONSOLE-R-034 CONSOLE-R-054 CONSOLE-R-117 CONSOLE-R-124
import { api } from "./client"
import { APIProblemError } from "./problems"
import type { components } from "./schema"

type LifecycleAction = components["schemas"]["LifecyclePreview"]["action"]
type LifecycleRequest = components["schemas"]["LifecycleActionRequest"]
type LifecyclePreview = components["schemas"]["LifecyclePreviewResponse"]
type LifecycleJob = components["schemas"]["DeploymentApplyResponse"]
type WorkspaceStatus = components["schemas"]["WorkspaceStatusResponse"]

function origin(): string {
  return window.location.origin
}

export async function getWorkspaceRuntime(workspace: string): Promise<WorkspaceStatus> {
  const { data, error } = await api.GET("/api/v1/workspaces/{ws}/status", {
    params: { path: { ws: workspace } },
  })
  if (error || data === undefined) throw new APIProblemError(error)
  return data
}

export async function previewModuleLifecycle(
  workspace: string,
  action: LifecycleAction,
  modules: string[],
  csrf: string,
): Promise<LifecyclePreview> {
  const { data, error } = await api.POST("/api/v1/workspaces/{ws}/modules/actions/{action}", {
    params: { path: { ws: workspace, action }, header: { Origin: origin() } },
    headers: { "X-CSRF-Token": csrf },
    body: { modules },
  })
  if (error || data === undefined || !("preview" in data)) throw new APIProblemError(error ?? { code: "lifecycle_response_invalid" })
  return data
}

export async function executeModuleLifecycle(
  workspace: string,
  action: LifecycleAction,
  request: LifecycleRequest,
  csrf: string,
  idempotencyKey: string,
): Promise<LifecycleJob> {
  const { data, error } = await api.POST("/api/v1/workspaces/{ws}/modules/actions/{action}", {
    params: {
      path: { ws: workspace, action },
      header: { Origin: origin(), "Idempotency-Key": idempotencyKey },
    },
    headers: { "X-CSRF-Token": csrf },
    body: request,
  })
  if (error || data === undefined || !("job" in data)) throw new APIProblemError(error ?? { code: "lifecycle_response_invalid" })
  return data
}

// A preview submits only a historical target; execution confirmation stays absent.
export async function previewWorkspaceRollback(
  workspace: string,
  deployment: string,
  csrf: string,
): Promise<components["schemas"]["RollbackPreviewResponse"]> {
  const { data, error } = await api.POST("/api/v1/workspaces/{ws}/actions/rollback", {
    params: { path: { ws: workspace }, header: { Origin: origin() } },
    headers: { "X-CSRF-Token": csrf },
    body: { deployment_id: deployment },
  })
  if (error || data === undefined || !("preview" in data)) throw new APIProblemError(error ?? { code: "rollback_response_invalid" })
  return data
}

// Executes exactly the previewed impact with a fresh one-use step-up proof.
export async function executeWorkspaceRollback(
  workspace: string,
  preview: components["schemas"]["RollbackPreview"],
  proof: string,
  csrf: string,
  idempotencyKey: string,
): Promise<LifecycleJob> {
  const { data, error } = await api.POST("/api/v1/workspaces/{ws}/actions/rollback", {
    params: {
      path: { ws: workspace },
      header: { Origin: origin(), "Idempotency-Key": idempotencyKey },
    },
    headers: { "X-CSRF-Token": csrf },
    body: {
      deployment_id: preview.target_deployment,
      expected_active_deployment: preview.active_deployment,
      expected_digest: preview.digest,
      allow_risky: preview.guarded_changes.length > 0,
      confirmed_deployment_id: preview.target_deployment,
      confirmed_guarded_changes: preview.guarded_changes,
      step_up_proof: proof,
    },
  })
  if (error || data === undefined || !("job" in data)) throw new APIProblemError(error ?? { code: "rollback_response_invalid" })
  return data
}
