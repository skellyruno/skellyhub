FROM python:3.12-slim
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 SKELLY_DATA_DIR=/data SKELLY_PRODUCTION=1
WORKDIR /srv
COPY server/requirements.txt /srv/server/requirements.txt
RUN pip install --no-cache-dir -r /srv/server/requirements.txt && useradd -r -m -u 10001 skelly
COPY server /srv/server
RUN mkdir -p /data && chown -R skelly:skelly /data /srv
USER skelly
EXPOSE 8000
CMD ["uvicorn", "server.main:app", "--host", "0.0.0.0", "--port", "8000", "--workers", "1"]
