"""Ask on the controlling terminal, keeping stdin and stdout for data."""


def confirm(preview, question) -> bool | None:
    """Return None on EOF to distinguish it from declining the prompt."""
    with (
        open("/dev/tty", encoding="utf-8") as reader,
        open("/dev/tty", "w", encoding="utf-8") as writer,
    ):
        print(preview, end="" if preview.endswith("\n") else "\n", file=writer)
        print(f"{question} [y/N] ", end="", file=writer, flush=True)
        answer = reader.readline()
        if not answer:
            return None
        return answer.strip().lower() in ("y", "yes")
