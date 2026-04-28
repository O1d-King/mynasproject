# 测试文件上传脚本
$uri = "http://localhost:8080/api/upload"
$filePath = ".\test_upload.txt"
$savePath = ".\uploads"

# 创建请求
$request = [System.Net.HttpWebRequest]::Create($uri)
$request.Method = "POST"
$request.ContentType = "multipart/form-data; boundary=---------------------------7d82751e2bc0858"

# 创建请求流
$requestStream = $request.GetRequestStream()

# 写入表单数据
$formData = "-----------------------------7d82751e2bc0858`r`n"
$formData += "Content-Disposition: form-data; name=`"path`"`r`n`r`n"
$formData += "$savePath`r`n"
$formData += "-----------------------------7d82751e2bc0858`r`n"
$formData += "Content-Disposition: form-data; name=`"file`"; filename=`"test_upload.txt`"`r`n"
$formData += "Content-Type: text/plain`r`n`r`n"
$formDataBytes = [System.Text.Encoding]::UTF8.GetBytes($formData)
$requestStream.Write($formDataBytes, 0, $formDataBytes.Length)

# 写入文件内容
$fileBytes = [System.IO.File]::ReadAllBytes($filePath)
$requestStream.Write($fileBytes, 0, $fileBytes.Length)

# 写入结束边界
$endBoundary = "`r`n-----------------------------7d82751e2bc0858--`r`n"
$endBoundaryBytes = [System.Text.Encoding]::UTF8.GetBytes($endBoundary)
$requestStream.Write($endBoundaryBytes, 0, $endBoundaryBytes.Length)
$requestStream.Close()

# 获取响应
$response = $request.GetResponse()
$responseStream = $response.GetResponseStream()
$reader = New-Object System.IO.StreamReader($responseStream)
$responseText = $reader.ReadToEnd()
$reader.Close()
$responseStream.Close()
$response.Close()

# 输出响应
Write-Host "Upload response:" 
Write-Host $responseText
