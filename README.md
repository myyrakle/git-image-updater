# Image Updater API

- ArgoCD 환경에서 Git으로 이미지 태그를 업데이트하는 간단한 API 서버
- Kustomization 필요

## 사용법

### 1. 환경변수 설정

```bash
cp .env.example .env
# .env 파일을 편집하여 실제 값 입력
```

### 2. 로컬 실행

```bash
go mod download
go run main.go
```

### 3. Docker 실행

```bash
docker build -t image-updater-api .
docker run -p 8000:8000 --env-file .env image-updater-api
```

### 4. K8s 실행

yaml 파일 작성

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: image-updater-api
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: image-updater-api
  template:
    metadata:
      labels:
        app: image-updater-api
    spec:
      containers:
        - name: image-updater-api
          image: myyrakle/git-image-updater:v0.1.0
          ports:
            - containerPort: 8000
          env:
            - name: API_KEY
              value: "....."
            - name: GIT_REPO
              value: "https://github.com/test/repo.git"
            - name: GIT_USER
              value: "argocd-bot"
            - name: GIT_EMAIL
              value: "dev@test.net"
            - name: GIT_TOKEN
              value: "ghp_..."
            - name: PORT
              value: "8000"
          livenessProbe:
            httpGet:
              path: /health
              port: 8000
            initialDelaySeconds: 10
            periodSeconds: 30
          readinessProbe:
            httpGet:
              path: /health
              port: 8000
            initialDelaySeconds: 5
            periodSeconds: 10
---
apiVersion: v1
kind: Service
metadata:
  name: image-updater-api
  namespace: default
spec:
  type: ClusterIP
  ports:
    - port: 8000
      targetPort: 8000
      protocol: TCP
  selector:
    app: image-updater-api
```

```bash
kubectl apply -f image-updater.yaml
```

## API

### POST /update-image

이미지 태그 업데이트

**Headers:**

```
Authorization: Bearer <API_KEY>
```

**Body:**

```json
{
  "image_name": "visualizable-log-backend",
  "new_tag": "v1.0.0"
}
```

**Response:**

```json
{
  "status": "success",
  "message": "Updated visualizable-log-backend to v1.0.0",
  "commit": "Update visualizable-log-backend to v1.0.0"
}
```

### GET /health

헬스체크

**Response:**

```json
{
  "status": "ok"
}
```

## 예제

```bash
curl -X POST http://localhost:8000/update-image \
  -H "Authorization: Bearer your-api-key" \
  -H "Content-Type: application/json" \
  -d '{
    "image_name": "visualizable-log-backend",
    "new_tag": "v1.0.0"
  }'
```
