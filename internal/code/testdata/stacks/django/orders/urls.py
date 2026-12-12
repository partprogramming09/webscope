from django.urls import path, re_path
from rest_framework.routers import DefaultRouter
from . import views
from .views import AuditViewSet, OrderDetailView, OrderViewSet

router = DefaultRouter()
router.register(r'drf-orders', OrderViewSet)
router.register(r'audits', AuditViewSet)

urlpatterns = [
    path('orders/', views.list_orders),
    path('orders/create/', views.create_order),
    re_path(r'^orders/(?P<pk>[0-9]+)/$', OrderDetailView.as_view()),
] + router.urls
