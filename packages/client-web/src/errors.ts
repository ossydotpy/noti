export interface Problem {
  type: string
  title: string
  status: number
  detail: string
  code: string
  fields?: Record<string, string>
}

export interface NotiErrorInit {
  status: number
  code: string
  title: string
  detail: string
  fields?: Record<string, string>
  problem?: Problem
  cause?: unknown
}

export class NotiError extends Error {
  readonly status: number
  readonly code: string
  readonly title: string
  readonly detail: string
  readonly fields: Record<string, string> | undefined
  readonly problem: Problem | undefined
  readonly cause: unknown

  constructor(init: NotiErrorInit) {
    super(init.detail, init.cause === undefined ? undefined : { cause: init.cause })
    this.name = 'NotiError'
    this.status = init.status
    this.code = init.code
    this.title = init.title
    this.detail = init.detail
    this.fields = init.fields === undefined ? undefined : { ...init.fields }
    this.problem = init.problem
    this.cause = init.cause
  }
}
