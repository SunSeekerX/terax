import 'package:http/http.dart' as http;

http.Client createDefaultHttpClient(Duration connectionTimeout) => http.Client();
