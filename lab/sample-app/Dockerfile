FROM python:3.13-alpine
RUN adduser -D -u 10001 appuser
WORKDIR /app
COPY lab/sample-app/app.py /app/app.py
USER 10001
EXPOSE 8080
ENTRYPOINT ["python", "/app/app.py"]
