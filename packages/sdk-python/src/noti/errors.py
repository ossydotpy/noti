from __future__ import annotations

from typing import Any


class NotiError(Exception):
    def __init__(
        self,
        *,
        status: int,
        code: str,
        title: str,
        detail: str,
        fields: dict[str, Any] | None = None,
        problem: dict[str, Any] | None = None,
    ) -> None:
        super().__init__(detail)
        self.status = status
        self.code = code
        self.title = title
        self.detail = detail
        self.fields = fields
        self.problem = problem

    def __str__(self) -> str:
        return f"{self.code} (HTTP {self.status}): {self.detail}"
