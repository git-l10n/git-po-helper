"""Restore a prechecked open PR before returning control to the batch."""

import signal
import time

from .common import Error, api

_FAILED = object()


class RecoveryError(Error):
    def __init__(self, message, interrupted):
        super().__init__(message)
        self.exit_code = 130 if interrupted else 1


class _Recovery:
    def __init__(self, repo, number, progress):
        self.progress = progress
        self.repo = repo
        self.number = number
        self.interrupted = False
        self.failure = None
        self.last = "unknown"

    def interrupt(self, *_):
        self.interrupted = True

    def attempt(self, func, *args, **kwargs):
        try:
            return func(*args, **kwargs)
        except KeyboardInterrupt:
            self.interrupt()
        except Error:
            return _FAILED
        except Exception:
            self.failure = self.failure or "unexpected recovery exception"

    def request(self, state=None):
        options = dict(method="PATCH", data={"state": state}) if state else {}
        return api(self.repo, f"pulls/{self.number}", **options)

    def check(self, result):
        if result is _FAILED:
            self.last = "request failed"
            return self.last
        self.last = "invalid response"
        if isinstance(result, dict):
            if result.get("merged") or result.get("merged_at"):
                self.last = "merged"
            elif result.get("state") in ("open", "closed"):
                self.last = result["state"]
        return self.last

    def recover(self, uncertain):
        if uncertain:
            current = self.attempt(self.request)
            if self.check(current) in ("open", "merged"):
                return current
        for retry, delay in enumerate((0, 1, 2, 4)):
            # A failed terminal must never prevent recovery.
            if self.progress:
                try:
                    self.progress(self.number, retry, uncertain)
                except KeyboardInterrupt:
                    self.interrupt()
                except Exception:
                    self.progress = None
            if delay:
                self.attempt(time.sleep, delay)
            merged = self.check(self.attempt(self.request, "open")) == "merged"
            current = self.attempt(self.request)
            if merged:
                self.last = "merged"
                return
            if self.check(current) in ("open", "merged"):
                return current

    def run(self):
        uncertain = True
        try:
            result = self.request("closed")
            if self.check(result) == "merged":
                return
            uncertain = self.last != "closed"
            if uncertain:
                self.failure = "invalid close response"
        except Error as exc:
            self.failure = str(exc)
            if exc.status in (400, 401, 403, 404, 405, 422):
                self.last = "close rejected"
        except KeyboardInterrupt:
            self.interrupt()
        except Exception:
            self.failure = "unexpected close exception"
        finally:
            if self.last not in ("merged", "close rejected"):
                restored = self.recover(uncertain)
            else:
                restored = None
        return restored

    def verify(self):
        reason = self.failure or self.last
        if self.interrupted:
            reason = f"interrupted ({reason})"
        if self.last not in ("merged", "open", "close rejected"):
            reason = (
                f"possibly still closed after 4 attempts ({self.last}). {reason}\n"
                f"Check https://github.com/{self.repo}/pull/{self.number}\n"
                f"If closed and unmerged, run:\n  gh pr reopen {self.number} --repo {self.repo}"
            )
        elif self.last == "open" and not (self.interrupted or self.failure):
            return
        raise RecoveryError(
            f"{self.repo} #{self.number} trigger unconfirmed: " f"{reason}",
            self.interrupted,
        )


def close_and_reopen(repo, number, progress=None):
    """Main thread only. Return the verified open PR or raise RecoveryError."""
    recovery = _Recovery(repo, number, progress)
    previous = signal.signal(signal.SIGINT, recovery.interrupt)
    try:
        result = recovery.run()
    finally:
        signal.signal(signal.SIGINT, previous)
    recovery.verify()
    return result
