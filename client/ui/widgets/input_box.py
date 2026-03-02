from textual.widget import Widget


class InputBox(Widget):
    """Placeholder input widget.

    This is a minimal scaffold. Real input handling and message dispatch
    will be implemented later when the networking is wired up.
    """

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.buffer = ""

    def submit(self) -> str:
        value = self.buffer
        self.buffer = ""
        return value
