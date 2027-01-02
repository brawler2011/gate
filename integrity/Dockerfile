FROM python:3.12-slim

WORKDIR /app
RUN pip install --no-cache-dir \
    tree-sitter==0.27.0 \
    tree-sitter-language-pack==0.13.0

COPY analyzer /app/analyzer
COPY server.py /app/server.py

USER 10001:10001
EXPOSE 8091

HEALTHCHECK --interval=10s --timeout=3s --start-period=15s --start-interval=2s \
    CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8091/health', timeout=2)"

CMD ["python", "-u", "/app/server.py"]
