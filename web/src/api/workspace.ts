// REQUIREMENTS: CONSOLEUX-R-014 CONSOLEUX-R-027
// Read-only clients used by the overview and the Module detail page.
import { api } from "./client"
import { APIProblemError } from "./problems"
import type { components } from "./schema"

export type DeploymentState = components["schemas"]["DeploymentState"]
export type ModuleCommand = components["schemas"]["ModuleCommand"]
type DeploymentList = components["schemas"]["DeploymentListResponse"]
type DeploymentDetail = components["schemas"]["DeploymentDetailResponse"]
type ModuleCommandList = components["schemas"]["ModuleCommandListResponse"]
type ModuleJob = components["schemas"]["DeploymentApplyResponse"]

function requireData<T>(data: T | undefined, error: unknown): T {
  if (error || data === undefined) throw new APIProblemError(error)
  return data
}

export async function listDeployments(workspace: string, limit = 10): Promise<DeploymentList> {
  const { data, error } = await api.GET("/api/v1/workspaces/{ws}/deployments", {
    params: { path: { ws: workspace }, query: { limit } },
  })
  return requireData(data, error)
}

export async function getDeployment(workspace: string, id: string): Promise<DeploymentDetail> {
  const { data, error } = await api.GET("/api/v1/workspaces/{ws}/deployments/{id}", {
    params: { path: { ws: workspace, id } },
  })
  return requireData(data, error)
}

export async function listModuleCommands(workspace: string, module: string): Promise<ModuleCommandList> {
  const { data, error } = await api.GET("/api/v1/workspaces/{ws}/modules/{module}/commands", {
    params: { path: { ws: workspace, module } },
  })
  return requireData(data, error)
}

export async function invokeModuleCommand(
  workspace: string,
  command: ModuleCommand,
  parameters: Record<string, string | number | boolean>,
  csrf: string,
  idempotencyKey: string,
): Promise<ModuleJob> {
  const { data, error } = await api.POST("/api/v1/workspaces/{ws}/modules/{module}/commands/{command}/actions/invoke", {
    params: {
      path: { ws: workspace, module: command.module, command: command.id },
      header: { Origin: window.location.origin, "Idempotency-Key": idempotencyKey },
    },
    headers: { "X-CSRF-Token": csrf },
    body: { command_digest: command.digest, parameters },
  })
  return requireData(data, error)
}
