FROM python:3.8-slim
WORKDIR /app
RUN pip install --no-cache-dir \
      "bottle>=0.12,<0.13" \
      "cherrypy==18.8.0" \
      "python-dateutil" \
      "wsgi-request-logger" \
      "simplejson" \
      "apsw"
ENV PYTHONPATH=/app:/app/externals
CMD ["python3", "/app/stracker.py", "--stracker_ini", "/data/stracker.ini"]
