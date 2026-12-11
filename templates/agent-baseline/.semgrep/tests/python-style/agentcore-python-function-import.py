# ok: agentcore-python-function-import
import datetime


def load():
    # ruleid: agentcore-python-function-import
    import pathlib as paths

    return paths.Path.cwd()


class Clock:
    async def today(self, local):
        if local:
            # ruleid: agentcore-python-function-import
            from datetime import date as day

            return day.today()
        # ok: agentcore-python-function-import
        return datetime.date.today()
