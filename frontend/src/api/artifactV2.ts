import { http } from './http'

type Source =
  | { kind: 'ci'; attemptId: string; revision?: string }
  | { kind: 'external'; batchId: string; revision?: string }

interface Output {
  name: string
  repositoryId: string
  version?: string
}

export type ArtifactOutput =
  | (Output & { type: 'image'; path: string; digest?: string; platform?: string })
  | (Output & { type: 'file'; objectKey: string; objectVersion?: string; format: string; sha256?: string; sizeBytes?: number })

export interface ArtifactRegistration {
  source: Source
  outputs: ArtifactOutput[]
}

export interface ArtifactReceipt {
  id: string
  outputs: Record<string, {
    originId: string
    artifactId?: string
    locationId?: string
    state: 'pending' | 'missing_digest'
  }>
}

export async function registerArtifacts(app: string, key: string, registration: ArtifactRegistration) {
  const { data } = await http.post<ArtifactReceipt>(
    `/api/v2/apps/${encodeURIComponent(app)}/artifact-registrations`,
    registration,
    { headers: { 'Idempotency-Key': key } },
  )
  return data
}
