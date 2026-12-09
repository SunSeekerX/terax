import 'package:flutter/widgets.dart';
import 'api_client.dart';

/// L3 垂直业务积木最小接口（对标 Go 后端 host.Module）
abstract class TeraxFeature {
  String get id;
  String get title;
  IconData get icon;
  Widget buildPage(BuildContext context, TeraxApiClient api);
}
