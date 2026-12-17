import { http } from './http'
import type {
  ApplicationDataResponse,
  ApplicationListParams,
  ApplicationListResponse,
  ApplicationWorkbenchResponse,
  ApplicationOptionListResponse,
  ApplicationPayload,
} from '../types/application'

export async function listApplications(params: ApplicationListParams): Promise<ApplicationListResponse> {
  const response = await http.get<ApplicationListResponse>('/applications', { params })
  return response.data
}

// 后端单页最多返回 100 条（resolvedPageSize 的 maxPageSize 上限），
// 应用总数超过 100 时一次拉取会被静默截断，导致下拉里缺少排在后面的应用。
const APPLICATION_PAGE_SIZE_MAX = 100

export async function listAllApplications(params: ApplicationListParams = {}): Promise<ApplicationListResponse> {
  const requested = Number(params.page_size) || APPLICATION_PAGE_SIZE_MAX
  const pageSize = Math.min(Math.max(requested, 1), APPLICATION_PAGE_SIZE_MAX)
  const first = await listApplications({ ...params, page: 1, page_size: pageSize })
  const items = [...first.data]
  const total = Number(first.total) || items.length
  let page = 1
  while (items.length < total) {
    page += 1
    const next = await listApplications({ ...params, page, page_size: pageSize })
    if (next.data.length === 0) {
      break
    }
    items.push(...next.data)
    if (next.data.length < pageSize) {
      break
    }
  }
  return { ...first, data: items, page: 1, page_size: pageSize, total }
}

export async function getApplicationWorkbench(params: ApplicationListParams): Promise<ApplicationWorkbenchResponse> {
  const response = await http.get<ApplicationWorkbenchResponse>('/applications/workbench', { params })
  return response.data
}

export async function getApplicationByID(id: string): Promise<ApplicationDataResponse> {
  const response = await http.get<ApplicationDataResponse>(`/applications/${id}`)
  return response.data
}

export async function listApplicationOptions(): Promise<ApplicationOptionListResponse> {
  const response = await http.get<ApplicationOptionListResponse>('/applications/options')
  return response.data
}

export async function createApplication(payload: ApplicationPayload): Promise<ApplicationDataResponse> {
  const response = await http.post<ApplicationDataResponse>('/applications', payload)
  return response.data
}

export async function updateApplication(id: string, payload: ApplicationPayload): Promise<ApplicationDataResponse> {
  const response = await http.put<ApplicationDataResponse>(`/applications/${id}`, payload)
  return response.data
}

export async function deleteApplication(id: string): Promise<void> {
  await http.delete(`/applications/${id}`)
}

export interface ApplicationApprovalFlowBindingResponse {
  data: { application_id: string; approval_flow_id: string }
}

export async function getApplicationApprovalFlowBinding(id: string): Promise<ApplicationApprovalFlowBindingResponse> {
  const response = await http.get<ApplicationApprovalFlowBindingResponse>(`/applications/${encodeURIComponent(id)}/approval-flow`)
  return response.data
}

export async function updateApplicationApprovalFlowBinding(id: string, approvalFlowID: string): Promise<ApplicationApprovalFlowBindingResponse> {
  const response = await http.put<ApplicationApprovalFlowBindingResponse>(`/applications/${encodeURIComponent(id)}/approval-flow`, {
    approval_flow_id: approvalFlowID,
  })
  return response.data
}
