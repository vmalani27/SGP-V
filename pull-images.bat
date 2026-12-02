@echo off
setlocal EnableDelayedExpansion

echo ==================================================
echo LabOps: Pulling Images from Amazon ECR Public
echo ==================================================
echo.

set "TAG=dev"
if "%ECR_REGISTRY%"=="" (
    set "REGISTRY=public.ecr.aws/i9t1l0m7"
) else (
    set "REGISTRY=%ECR_REGISTRY%"
)

echo [1/7] Pulling Git Server Image (%REGISTRY%/labops-git-server:latest)...
docker pull %REGISTRY%/labops-git-server:latest

echo.
echo [2/7] Pulling Base Ubuntu Lab Image (%REGISTRY%/labops-ubuntu:%TAG%)...
docker pull %REGISTRY%/labops-ubuntu:%TAG%
docker tag %REGISTRY%/labops-ubuntu:%TAG% labops-ubuntu:latest
docker tag %REGISTRY%/labops-ubuntu:%TAG% sgp-lab-ubuntu:latest

echo.
echo [3/7] Pulling Base CentOS Lab Image (%REGISTRY%/labops-centos:%TAG%)...
docker pull %REGISTRY%/labops-centos:%TAG%
docker tag %REGISTRY%/labops-centos:%TAG% labops-centos:latest
docker tag %REGISTRY%/labops-centos:%TAG% sgp-lab-centos:latest

echo.
echo [4/7] Pulling Docker-in-Docker Lab Image (%REGISTRY%/labops-docker:%TAG%)...
docker pull %REGISTRY%/labops-docker:%TAG%
docker tag %REGISTRY%/labops-docker:%TAG% labops-docker:latest
docker tag %REGISTRY%/labops-docker:%TAG% sgp-lab-docker:latest

echo.
echo [5/7] Pulling Docker Fundamentals Lab Image (%REGISTRY%/labops-docker-fundamentals:%TAG%)...
docker pull %REGISTRY%/labops-docker-fundamentals:%TAG%
docker tag %REGISTRY%/labops-docker-fundamentals:%TAG% labops-docker-fundamentals:latest
docker tag %REGISTRY%/labops-docker-fundamentals:%TAG% sgp-lab-docker-fundamentals:latest

echo.
echo [6/7] Pulling Docker Build Lab Image (%REGISTRY%/labops-docker-build:%TAG%)...
docker pull %REGISTRY%/labops-docker-build:%TAG%
docker tag %REGISTRY%/labops-docker-build:%TAG% labops-docker-build:latest
docker tag %REGISTRY%/labops-docker-build:%TAG% sgp-lab-docker-build:latest

echo.
echo [7/7] Pulling Git Fundamentals Lab Image (%REGISTRY%/labops-git-fundamentals:%TAG%)...
docker pull %REGISTRY%/labops-git-fundamentals:%TAG%
docker tag %REGISTRY%/labops-git-fundamentals:%TAG% labops-git-fundamentals:latest
docker tag %REGISTRY%/labops-git-fundamentals:%TAG% sgp-lab-git-fundamentals:latest

echo.
echo ==================================================
echo SUCCESS: All LabOps public ECR images are ready!
echo ==================================================
pause
