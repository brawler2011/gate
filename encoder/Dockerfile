FROM python:3.12-slim
RUN pip install --no-cache-dir numpy==2.5.5 onnxruntime==1.32.0 tokenizers==0.23.3 \
    && mkdir /weights && chown 10001:10001 /weights
USER 10001:10001
COPY server.py /server.py
CMD ["python", "-u", "/server.py"]
