export type RuntimeName = 'docker' | 'podman'
export type RuntimePreference = 'auto' | RuntimeName

export interface RuntimeFeatures {
  containers: boolean
  images: boolean
  volumes: boolean
  networks: boolean
  compose: boolean
  swarm: boolean
  pods: boolean
  generate_systemd: boolean
  quadlet: boolean
}

export interface RuntimeEntry {
  name: RuntimeName
  installed: boolean
  available: boolean
  version?: string
  api_version?: string
  socket?: string
  rootless: boolean
  cli_path?: string
  compose?: string
  features: RuntimeFeatures
  reason_code?: string
  error?: string
}

export interface SwarmStatus {
  installed: boolean
  available: boolean
  state: string
  is_manager: boolean
  node_id?: string
  node_addr?: string
  nodes: number
  managers: number
  error?: string
  reason_code?: string
  hints?: string[]
}

export interface K3sStatus {
  supported: boolean
  installed: boolean
  role?: string
  version?: string
  cli?: string
  kubeconfig?: string
  service_state?: string
  reachable: boolean
  reason_code?: string
  error?: string
}

export interface RuntimeInfo {
  os: string
  supported: boolean
  preference: RuntimePreference
  active: RuntimeName
  active_available: boolean
  fallback: boolean
  runtimes: RuntimeEntry[]
  swarm: SwarmStatus
  k3s: K3sStatus
}

export interface SwarmPort {
  protocol: string
  target_port: number
  published_port: number
  publish_mode?: string
}

export interface SwarmService {
  id: string
  name: string
  mode: string
  replicas: string
  running: number
  desired: number
  image: string
  ports: SwarmPort[]
  ports_text: string
  update_state?: string
  update_message?: string
  stack?: string
  updated_at?: string
}

export interface SwarmNode {
  id: string
  hostname: string
  status: string
  availability: string
  manager_status: string
  engine_version: string
  self: boolean
}

export interface SwarmTask {
  id: string
  name: string
  service: string
  image: string
  node: string
  desired_state: string
  current_state: string
  error?: string
}

export interface SwarmStack {
  name: string
  services: number
  orchestrator: string
}

export interface K3sOverview {
  namespaces: number
  nodes: number
  nodes_ready: number
  deployments: number
  deployments_ready: number
  pods: number
  pods_running: number
  services: number
  ingresses: number
  problems: K3sPod[]
  errors?: Record<string, string>
}

export interface K3sNamespace {
  name: string
  status: string
  created_at: number
}

export interface K3sNode {
  name: string
  ready: boolean
  status: string
  roles: string
  version: string
  internal_ip: string
  os: string
  cpu: string
  memory: string
  created_at: number
}

export interface K3sDeployment {
  namespace: string
  name: string
  replicas: number
  ready: number
  updated: number
  available: number
  images: string[]
  created_at: number
}

export interface K3sPod {
  namespace: string
  name: string
  ready: string
  status: string
  restarts: number
  node: string
  pod_ip: string
  containers: string[]
  created_at: number
}

export interface K3sService {
  namespace: string
  name: string
  type: string
  cluster_ip: string
  external_ip: string
  ports: string
  created_at: number
}

export interface K3sIngress {
  namespace: string
  name: string
  class: string
  hosts: string[]
  paths: string[]
  address: string
  tls: boolean
  created_at: number
}

export type K3sKind = 'pods' | 'deployments' | 'services' | 'ingresses' | 'nodes' | 'namespaces'
export type Tone = 'ok' | 'warn' | 'bad' | 'muted'
