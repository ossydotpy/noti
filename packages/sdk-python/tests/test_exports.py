# importing a removed legacy alias raises ImportError
# canonical model names remain importable from the package root
import pytest

import noti


@pytest.mark.parametrize("alias", ["Notification", "Session", "RevokeSessionResult"])
def test_removed_legacy_aliases_raise_import_error(alias):
    with pytest.raises(ImportError):
        exec(f"from noti import {alias}")


def test_canonical_names_are_exported():
    for name in ("NotificationAck", "SessionTokens", "RevokeResult", "Channel", "Priority"):
        assert name in noti.__all__
        assert getattr(noti, name) is not None
