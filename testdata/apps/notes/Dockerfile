# The notes demo app. Stages: deps builds a virtualenv with the pinned app
# dependencies (the image's own pip installs them, so the virtualenv has
# none), tests adds the test dependencies and the suite for the test
# audit, and app, the last and default, copies the virtualenv onto a clean
# image.
FROM python:3.13.18-slim-trixie AS deps
ENV PIP_DISABLE_PIP_VERSION_CHECK=1 PIP_NO_CACHE_DIR=1 PIP_ROOT_USER_ACTION=ignore
RUN python -m venv --without-pip /venv
COPY requirements.txt /tmp/
RUN pip --python /venv/bin/python install --require-hashes -r /tmp/requirements.txt

# The sandbox mounts a read-only root and a /tmp tmpfs, so nothing writes
# bytecode or a pytest cache, and HOME is /tmp.
FROM deps AS tests
COPY requirements-dev.txt /tmp/
RUN pip --python /venv/bin/python install --require-hashes -r /tmp/requirements-dev.txt
ENV PATH=/venv/bin:$PATH PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 HOME=/tmp
WORKDIR /srv
COPY pytest.ini ./
COPY notes ./notes
COPY tests ./tests
USER 65532:65532
CMD ["pytest"]

FROM python:3.13.18-slim-trixie AS app
ENV PATH=/venv/bin:$PATH PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
COPY --from=deps /venv /venv
WORKDIR /srv
COPY notes ./notes
USER 65532:65532
EXPOSE 8000
CMD ["python", "-m", "notes", "serve"]
