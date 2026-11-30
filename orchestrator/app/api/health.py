from fastapi import APIRouter, Depends

from app.services.docker_service import DockerService, get_docker_service
from app.services.image_update_service import ImageUpdateService, get_image_update_service
from app.utils.auth import verify_orchestrator_secret

router = APIRouter(tags=["health"])


@router.get("/health")
def health(docker_svc: DockerService = Depends(get_docker_service)):
    try:
        docker_info = docker_svc.client.info()
        return {
            "status": "ok",
            "docker": "connected",
            "server_version": docker_info.get("ServerVersion", "unknown"),
        }
    except Exception as e:
        return {
            "status": "degraded",
            "docker": "disconnected",
            "error": str(e),
        }


@router.get("/health/images", dependencies=[Depends(verify_orchestrator_secret)])
def image_status(
    update_svc: ImageUpdateService = Depends(get_image_update_service),
):
    return update_svc.get_cached_status()


@router.post("/health/images/check", dependencies=[Depends(verify_orchestrator_secret)])
def check_image_updates(
    update_svc: ImageUpdateService = Depends(get_image_update_service),
):
    return update_svc.check_for_updates(force_manifest=True)


@router.post("/health/images/pull-labs", dependencies=[Depends(verify_orchestrator_secret)])
def pull_lab_updates(
    update_svc: ImageUpdateService = Depends(get_image_update_service),
):
    return update_svc.pull_updated_lab_images()
