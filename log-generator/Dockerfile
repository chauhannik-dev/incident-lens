FROM python:3.13-alpine

WORKDIR /app
COPY generate.py .
COPY fixtures ./fixtures

CMD ["python", "-u", "generate.py"]
