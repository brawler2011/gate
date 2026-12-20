FROM python:3.12-slim
RUN pip install --no-cache-dir numpy==2.5.5 onnxruntime==1.32.0 tokenizers==0.23.3 \
    && mkdir /weights && chown 10001:10001 /weights
USER 10001:10001
COPY server.py /server.py
HEALTHCHECK --interval=10s --timeout=3s --start-period=5m --start-interval=2s \
    CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8090/health', timeout=2)"
CMD ["python", "-u", "/server.py"]
