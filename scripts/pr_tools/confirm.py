"""Ask on the controlling terminal, keeping stdin and stdout for data."""


def confirm(preview, question):
    with (
        open("/dev/tty", encoding="utf-8") as reader,
        open("/dev/tty", "w", encoding="utf-8") as writer,
    ):
        print(preview, end="" if preview.endswith("\n") else "\n", file=writer)
        print(f"{question} [y/N] ", end="", file=writer, flush=True)
        return reader.readline().strip().lower() in ("y", "yes")
