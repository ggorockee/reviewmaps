import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:mobile/ads/banner.dart';
import 'package:mobile/screens/home_screen.dart';
import 'package:mobile/screens/map_screen.dart';
import 'package:mobile/screens/notification_screen.dart';
import 'package:mobile/screens/profile_screen.dart';
import 'package:mobile/screens/auth/login_screen.dart';
import 'package:mobile/widgets/friendly.dart';
import 'package:mobile/widgets/auth_required_dialog.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:mobile/providers/location_provider.dart';
import 'package:mobile/providers/auth_provider.dart';
import 'package:mobile/services/version_service.dart';
import 'package:mobile/services/release_note_presenter.dart';


/// MainScreen
/// ------------------------------------------------------
/// 하단 탭 내비게이션 컨테이너.
/// - 탭: 홈 / 지도 / 알림 / 내정보
/// - 상태 보존: IndexedStack 사용 -> 탭 전환 시 각 화면의 상태(스크롤, 지도 컨트롤러 등) 유지
/// - 인증 체크: 알림/내정보 탭은 회원만 접근 가능
/// - 버전 체크: 앱 시작 시 업데이트 필요 여부 확인
class MainScreen extends ConsumerStatefulWidget {
  /// 초기 탭 인덱스 (푸시 알림 등에서 특정 탭으로 바로 이동할 때 사용)
  final int initialTabIndex;

  /// 알림 기록 탭으로 바로 이동할지 여부
  final bool openAlertHistoryTab;

  const MainScreen({
    super.key,
    this.initialTabIndex = 0,
    this.openAlertHistoryTab = false,
  });

  @override
  ConsumerState<MainScreen> createState() => _MainScreenState();
}

class _MainScreenState extends ConsumerState<MainScreen> {
  /// 현재 선택된 탭 인덱스
  int _selectedIndex = 0;

  /// 이 세션(앱 실행 동안)에서 업데이트 체크를 이미 했는지
  bool _didCheckUpdateOnce = false;

  /// 버전 체크 서비스
  final _versionService = VersionService();

  /// 탭별 루트 화면
  /// - const 생성자로 만들어 불필요한 리빌드 방지
  late List<Widget?> _tabs;

  bool _isTablet(BuildContext context) =>
      MediaQuery.of(context).size.shortestSide >= 600;


  @override
  void initState() {
    super.initState();

    // 초기 탭 인덱스 설정 (푸시 알림 등에서 전달받은 경우)
    _selectedIndex = widget.initialTabIndex;

    // 앱 시작 시 권한/위치 초기화 및 인증 상태 체크
    Future.microtask(() async{
      await ref.read(locationProvider.notifier).update();
      await ref.read(authProvider.notifier).checkAuthStatus();
    });

    _tabs = [
      _selectedIndex == 0 ? const HomeScreen() : null, // 비활성 탭 시작 시 유령 광고 요청 방지
      null, // MapScreen은 아직 생성하지 않음 -> 권한 팝업 안뜸
      null, // NotificationScreen도 lazy loading
      null, // ProfileScreen도 lazy loading
    ];

    // 초기 탭이 알림 탭인 경우 NotificationScreen 생성
    // 푸시 알림에서 진입한 경우 알림 기록 탭(index 1)으로 바로 이동
    if (_selectedIndex == 2) {
      _tabs[2] = NotificationScreen(
        initialTabIndex: widget.openAlertHistoryTab ? 1 : 0,
      );
    }

    WidgetsBinding.instance.addPostFrameCallback((_) {
      _maybeCheckUpdateOnFirstHome();

      // 알림 기록 탭으로 바로 이동 (푸시 알림 탭 시)
      if (widget.openAlertHistoryTab && _selectedIndex == 2) {
        // NotificationScreen의 TabController를 알림 기록 탭(index 1)으로 이동시키기 위해
        // GlobalKey를 사용하거나, 이벤트 버스를 사용할 수 있음
        // 여기서는 NotificationScreen이 openAlertHistoryTab을 처리하도록 함
      }
    });
  }

  /// 하단탭 탭 이벤트 핸들러
  void _onItemTapped(int index) async {
    if (_selectedIndex == index) return; // 같은 탭 재터치 시 무시(깜빡임 방지)

    // 알림(2) 또는 내정보(3) 탭 클릭 시 인증 체크
    if (index == 2 || index == 3) {
      final authState = ref.read(authProvider);

      // 일반 회원이 아니면 (비회원 또는 익명 사용자)
      if (!authState.isRegularUser) {
        final confirmed = await AuthRequiredDialog.show(context);

        if (confirmed == true && mounted) {
          // 로그인 화면으로 이동
          Navigator.of(context).push(
            MaterialPageRoute(
              builder: (context) => const LoginScreen(),
            ),
          );
        }
        return; // 탭 전환하지 않음
      }
    }

    setState(() {
      _selectedIndex = index;

      // Lazy loading
      if (index == 0 && _tabs[0] == null) {
        _tabs[0] = const HomeScreen();
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) _maybeCheckUpdateOnFirstHome();
        });
      }
      if (index == 1 && _tabs[1] == null) {
        _tabs[1] = const MapScreen();
      }
      if (index == 2 && _tabs[2] == null) {
        _tabs[2] = const NotificationScreen();
      }
      if (index == 3 && _tabs[3] == null) {
        _tabs[3] = const ProfileScreen();
      }
    });
  }

  /// 뒤로가기 버튼 처리
  Future<bool> _onWillPop() async {
    // 홈 탭이 아니면 홈으로 이동
    if (_selectedIndex != 0) {
      setState(() {
        _selectedIndex = 0;
        _tabs[0] ??= const HomeScreen();
      });
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _maybeCheckUpdateOnFirstHome();
      });
      return false;
    }

    // 홈 탭에서 뒤로가기 시 바로 종료
    return true;
  }

  @override
  Widget build(BuildContext context) {
    final bool isTab = _isTablet(context);
    final double maxScale = isTab ? 1.10 : 1.30;
    // 지도 조작성이 중요한 지도(1) 탭과 내정보(3) 탭에서는 하단 배너를 숨기고,
    // 홈(0)·알림(2) 탭에서만 유지(maintainState로 재요청 방지)
    final bool showBottomBanner = _selectedIndex == 0 || _selectedIndex == 2;

    return ClampTextScale(
      max: maxScale,
      child: PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop) return;
        final shouldPop = await _onWillPop();
        if (shouldPop && context.mounted) {
          // 앱 종료 (시스템 뒤로가기)
          SystemNavigator.pop();
        }
      },
      child: Scaffold(
      body: Column(
        children: [
          Expanded(
            child: IndexedStack(
              index: _selectedIndex,
              children: [
                _tabs[0] ?? const SizedBox.shrink(),
                _tabs[1] ?? const SizedBox.shrink(),
                _tabs[2] ?? const SizedBox.shrink(),
                _tabs[3] ?? const SizedBox.shrink(),
              ],
            ),
          ),
          Visibility(
            visible: showBottomBanner,
            maintainState: true,
            child: const AnchoredBannerAdWidget(),
          ),
        ],
      ),
      bottomNavigationBar: BottomNavigationBar(
        type: BottomNavigationBarType.fixed, // 탭 4개일 때도 안정
        items: [
          BottomNavigationBarItem(
            icon: Icon(Icons.home_outlined, size: isTab ? 30.0 : 24.0),
            label: '홈',
          ),
          BottomNavigationBarItem(
            icon: Icon(Icons.map_outlined, size: isTab ? 30.0 : 24.0),
            label: '지도',
          ),
          BottomNavigationBarItem(
            icon: Icon(Icons.notifications_outlined, size: isTab ? 30.0 : 24.0),
            label: '알림',
          ),
          BottomNavigationBarItem(
            icon: Icon(Icons.person_outline, size: isTab ? 30.0 : 24.0),
            label: '내정보',
          ),
        ],
        currentIndex: _selectedIndex,
        selectedItemColor: Theme.of(context).primaryColor,
        onTap: _onItemTapped,
        showUnselectedLabels: true,

        iconSize: isTab ? 30.0 : 24.0,
        selectedFontSize: isTab ? 16.0 : 12.0,
        unselectedFontSize: isTab ? 16.0 : 12.0,
      ),
      ),
    ),
    );
  }

  // ----------------------------------------------------------
  // 버전 체크 로직
  // ----------------------------------------------------------

  /// 홈 탭 첫 진입 시 1회만 업데이트 체크
  void _maybeCheckUpdateOnFirstHome() {
    if (_selectedIndex != 0) return; // 홈 탭이 아닐 때 무시
    if (_didCheckUpdateOnce) return; // 세션당 1회만
    _didCheckUpdateOnce = true;
    _checkAppVersion();
  }

  /// Firebase Remote Config 버전 정책을 통한 버전 체크
  ///
  /// 논리 버전(Logical Version) 기반으로 업데이트 필요 여부를 판단합니다.
  /// - current < min_version: 강제 업데이트 카드
  /// - current < latest_version: 권장 업데이트 카드 (스킵 기간 고려)
  /// - 그 밖: 업데이트한 직후라면 "새로워진 점" 카드를 한 번
  ///
  /// 한 번에 카드 하나만 띄웁니다.
  Future<void> _checkAppVersion() async {
    final cards = ReleaseNotePresenter();
    Future<void> whatsNew() async {
      if (mounted) await cards.showWhatsNew(context);
    }

    try {
      await _versionService.checkAndNotify(
        onForceUpdate: (result) {
          if (mounted) cards.showUpdate(context, result, forced: true);
        },
        onRecommendedUpdate: (result) {
          if (mounted) cards.showUpdate(context, result, forced: false);
        },
        onLatest: whatsNew,
        onError: (error) {
          // 버전 체크 실패(네트워크 등)여도 앱에 든 "새로워진 점"은 보여준다
          debugPrint('Version check failed: $error');
          whatsNew();
        },
      );
    } catch (e) {
      debugPrint('Version check error: $e');
    }
  }
}
