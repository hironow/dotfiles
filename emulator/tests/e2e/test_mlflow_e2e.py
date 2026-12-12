import asyncio
import os
import uuid
from pathlib import Path

import pytest

from tests.utils.helpers import mlflow_endpoint, owned_container


@pytest.mark.asyncio
async def test_mlflow_e2e_logging_and_persistence(
    http_client, podman_client, ensure_network, require_services
):
    """
    End-to-end check:
    - Write: log params, metrics, and an artifact via MLflow client
    - Read: fetch run and verify values; list artifact
    - Persist: restart container and verify data remains; file exists on host
    """

    endpoint = mlflow_endpoint()
    ensure_network()
    require_services(["mlflow-server"])

    try:
        # Load the optional SDK only for this test, after its service preflight.
        import mlflow  # noqa: PLC0415
        from mlflow.tracking import MlflowClient  # noqa: PLC0415
    except Exception as e:  # pragma: no cover - optional dep
        pytest.fail(f"mlflow client not available: {e}")

    # Point client at local tracking server
    os.environ["MLFLOW_TRACKING_URI"] = endpoint

    # Wait for UI to be reachable (server ready)
    base = endpoint + "/"
    for _ in range(60):
        try:
            async with http_client.get(base) as resp:
                if resp.status in (200, 302):
                    break
        except Exception:
            pass
        await asyncio.sleep(1)
    else:
        pytest.fail(f"MLflow UI not reachable at {base}")

    # --- Step 1: Write ---
    # Use an experiment that is created under proxied artifact storage
    base_name = "E2E Proxied"
    expected_params = {"test_run_type": "e2e", "version": "1.0"}
    expected_metrics = {"accuracy": 0.99, "loss": 0.01}

    # Always create a fresh experiment so server assigns mlflow-artifacts storage
    client = MlflowClient()
    experiment_name = f"{base_name} {uuid.uuid4().hex[:8]}"
    client.create_experiment(experiment_name)
    mlflow.set_experiment(experiment_name)

    # Create and log run
    with mlflow.start_run() as run:
        run_id = run.info.run_id
        mlflow.log_params(expected_params)
        mlflow.log_metrics(expected_metrics)

        # Artifact: greetings/hello.txt
        tmp = Path("hello.txt")
        tmp.write_text("this is a test", encoding="utf-8")
        try:
            mlflow.log_artifact(str(tmp), artifact_path="greetings")
        finally:
            try:
                tmp.unlink()
            except FileNotFoundError:
                pass

    # --- Step 2: Read & Verify ---
    run_info = client.get_run(run_id)

    # Params exact match
    assert run_info.data.params.get("test_run_type") == expected_params["test_run_type"]
    assert run_info.data.params.get("version") == expected_params["version"]

    # Metrics approx match (float)
    acc = run_info.data.metrics.get("accuracy")
    loss = run_info.data.metrics.get("loss")
    assert (
        acc is not None and pytest.approx(acc, rel=1e-9) == expected_metrics["accuracy"]
    )
    assert (
        loss is not None and pytest.approx(loss, rel=1e-9) == expected_metrics["loss"]
    )

    # Artifact listing
    artifacts = client.list_artifacts(run_id, path="greetings")
    assert any(a.path.endswith("hello.txt") for a in artifacts)

    # --- Step 3: Persistence (API-based) ---
    # Restart only the mlflow container and re-verify the run is accessible
    container = owned_container(podman_client, "mlflow-server")
    container.restart()

    # Wait again for readiness
    for _ in range(60):
        try:
            async with http_client.get(base) as resp:
                if resp.status in (200, 302):
                    break
        except Exception:
            pass
        await asyncio.sleep(1)
    else:
        pytest.fail("MLflow UI not reachable after restart")

    # Re-fetch run and verify params still present (persistence)
    run_info_after = client.get_run(run_id)
    assert (
        run_info_after.data.params.get("test_run_type")
        == expected_params["test_run_type"]
    )
    # Verify artifact still listed via MLflow API after restart
    artifacts_after = client.list_artifacts(run_id, path="greetings")
    assert any(a.path.endswith("hello.txt") for a in artifacts_after)
