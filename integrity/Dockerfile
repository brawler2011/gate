FROM python:3.12-slim

WORKDIR /app
RUN pip install --no-cache-dir \
    numpy==2.6.0 \
    scipy==1.18.1 \
    scikit-learn==1.10.0 \
    joblib==1.6.0 \
    tree-sitter==0.27.0 \
    tree-sitter-language-pack==0.13.0

COPY analyzer /app/analyzer
COPY model /app/model
COPY server.py /app/server.py

USER 10001:10001
EXPOSE 8091

HEALTHCHECK --interval=10s --timeout=3s --start-period=30s --start-interval=2s \
    CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8091/health', timeout=2)"

CMD ["python", "-u", "/app/server.py"]
