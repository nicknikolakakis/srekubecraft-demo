FROM python:3.13-slim@sha256:e48f59cdba69a3cbd9ed2cf0f348d90d45a8d350d98134cf1070bc106ee9ed90
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
RUN pip install --no-cache-dir anthropic==2.6.0
WORKDIR /app
COPY session.py claude-lock.json ./
USER 65534:65534
ENTRYPOINT ["python", "-I", "/app/session.py"]
