import { http } from './http'

interface Field {
  Key: string
  Type: string
  Optional: boolean
  Choices?: string[] | null
}
interface Schema {
  Fields: Field[] | null
  Artifacts: { Name: string; Kind: string; Format: string; Platform: string; Optional: boolean }[] | null
}
export interface Features {
  Observe: boolean
  Cancel: boolean
  Logs: boolean
  Reconcile: boolean
}
export interface Capability {
  Contract: {
    Ref: { Key: string; Version: string }
    Title: string
    Category: string
    Inputs: Schema
    Outputs: Schema
  }
  Adapters: { Name: string; Features: Features }[]
  Bindings: {
    Target: { App: string; Environment: string; Resource: string }
    Adapter: string
    Implementation: string
    Instance: string
    Features: Features
  }[]
}

export async function listCapabilities() {
  const { data } = await http.get<Capability[]>('/api/v2/capabilities')
  return data
}
