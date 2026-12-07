declare module 'node:test' {
  export function test(name: string, fn: () => void | Promise<void>): void
}

declare module 'node:assert/strict' {
  interface AssertStrict {
    equal(actual: unknown, expected: unknown, message?: string): void
    deepEqual(actual: unknown, expected: unknown, message?: string): void
    ok(value: unknown, message?: string): void
    rejects(
      promise: Promise<unknown>,
      validator?: (error: unknown) => boolean,
      message?: string,
    ): Promise<void>
    fail(message?: string): never
  }

  const assert: AssertStrict
  export default assert
}
