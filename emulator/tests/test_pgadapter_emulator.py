import pytest

from tests.utils.helpers import (
    owned_container,
    podman_client,
    service_address,
    wait_for_tcp,
)
from tests.utils.result import Error


def test_pgadapter_container_starts():
    host, port = service_address("pgadapter-emulator", 55432, "PGADAPTER_PORT")
    container = owned_container(podman_client(), "pgadapter-emulator")
    assert container.status == "running"
    match wait_for_tcp(host, port):
        case Error(message):
            pytest.fail(message)
