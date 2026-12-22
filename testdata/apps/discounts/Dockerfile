# The discounts test app. Its tests run under pytest from a virtualenv with
# no pip, as many Python images ship them. pytest comes from wheels/ with
# hashes checked, so the build needs no package index.
FROM python:3.13.18-slim-trixie AS tests
ENV PIP_DISABLE_PIP_VERSION_CHECK=1 PIP_NO_CACHE_DIR=1 PIP_ROOT_USER_ACTION=ignore
RUN python -m venv --without-pip /venv
COPY requirements-dev.txt /tmp/
COPY wheels /tmp/wheels
RUN pip --python /venv/bin/python install --no-index --find-links /tmp/wheels --require-hashes -r /tmp/requirements-dev.txt
# The sandbox mounts a read-only root and a /tmp tmpfs, so nothing writes
# bytecode or a pytest cache, and HOME is /tmp.
ENV PATH=/venv/bin:$PATH PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 HOME=/tmp
WORKDIR /srv
COPY pytest.ini ./
COPY discounts ./discounts
COPY tests ./tests
USER 65532:65532
CMD ["pytest", "-p", "no:cacheprovider"]
