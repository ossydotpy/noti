export interface NotiErrorInit {
  status: number;
  code: string;
  title: string;
  detail: string;
  fields?: Record<string, string>;
  problem?: unknown;
  cause?: unknown;
}

export class NotiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly title: string;
  readonly detail: string;
  readonly fields?: Record<string, string>;
  readonly problem?: unknown;

  constructor(init: NotiErrorInit) {
    super(init.detail, "cause" in init ? { cause: init.cause } : undefined);
    this.name = "NotiError";
    this.status = init.status;
    this.code = init.code;
    this.title = init.title;
    this.detail = init.detail;
    if (init.fields !== undefined) {
      this.fields = init.fields;
    }
    if (init.problem !== undefined) {
      this.problem = init.problem;
    }
  }
}
