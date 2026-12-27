# wcl-time 1.0.0

Утилита White Cat Linux для сверки часов через NTP. Опрашивает time.cloudflare.com, time.google.com и ntp.ubuntu.com. Для установки времени требуется согласие как минимум двух источников.

```sh
sudo fertege -a wcl-time
wcl-time --check
sudo wcl-time
```

Проверка с `--check` не меняет часы. Обычный запуск от root обновляет системное время и аппаратные часы. Для изменения только системного времени используйте `sudo wcl-time --no-rtc`.

## Сборка

```sh
go test ./...
CGO_ENABLED=0 go build -o wcl-time .
```
