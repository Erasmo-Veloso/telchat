"""Persistent token storage for CLI sessions.

Tokens are stored in a JSON file inside the user's config directory.
The directory name is configured in ``client.constants.APP_CONFIG_DIR``.

The file is readable only by the current user (0o600 on POSIX).
"""

from __future__ import annotations

import json
import os
import stat
from pathlib import Path
from typing import Optional

from client.constants import APP_CONFIG_DIR


def _config_dir() -> Path:
    """Return the platform-appropriate config directory."""
    if os.name == "nt":
        base = os.environ.get("APPDATA", Path.home() / "AppData" / "Roaming")
    else:
        base = os.environ.get("XDG_CONFIG_HOME", Path.home() / ".config")
    return Path(base) / APP_CONFIG_DIR


_TOKEN_FILE = _config_dir() / "tokens.json"


def save_tokens(access_token: str, refresh_token: str) -> None:
    """Persist tokens to disk."""
    _TOKEN_FILE.parent.mkdir(parents=True, exist_ok=True)
    _TOKEN_FILE.write_text(
        json.dumps({"access_token": access_token, "refresh_token": refresh_token}),
        encoding="utf-8",
    )
    # Restrict permissions (best-effort on Windows)
    try:
        _TOKEN_FILE.chmod(stat.S_IRUSR | stat.S_IWUSR)
    except OSError:
        pass


def load_tokens() -> dict[str, Optional[str]]:
    """Load tokens from disk. Returns empty dict if file missing/corrupt."""
    try:
        data = json.loads(_TOKEN_FILE.read_text(encoding="utf-8"))
        return {
            "access_token": data.get("access_token"),
            "refresh_token": data.get("refresh_token"),
        }
    except (FileNotFoundError, json.JSONDecodeError, OSError):
        return {}


def clear_tokens() -> None:
    """Delete persisted tokens."""
    try:
        _TOKEN_FILE.unlink(missing_ok=True)
    except OSError:
        pass
